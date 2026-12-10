package workspace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	downloadsVaultFilename    = "downloads.md"
	downloadsVaultDescription = "Index of files downloaded from Google Drive, Google Classroom, and Gmail."
)

// DownloadIndexRecord represents one downloaded file entry stored in the Memory Vault.
type DownloadIndexRecord struct {
	Section   string
	Filename  string
	SavedPath string
	SizeHuman string
	Account   string
	Reference string
}

func recordDownloadedFileInVault(client *GoogleClient, rec DownloadIndexRecord) (string, error) {
	if client == nil {
		return "", fmt.Errorf("google client cannot be nil")
	}
	vaultDir, err := resolveMemoryVaultDir(client.vaultDir)
	if err != nil {
		return "", err
	}

	client.downloadIndexMu.Lock()
	defer client.downloadIndexMu.Unlock()

	if err := os.MkdirAll(vaultDir, 0755); err != nil {
		return "", fmt.Errorf("failed creating vault directory %q: %w", vaultDir, err)
	}

	downloadsPath := filepath.Join(vaultDir, downloadsVaultFilename)
	existing := loadExistingDownloadsMarkdown(downloadsPath)
	entryLine := formatDownloadIndexLine(rec, time.Now().Format("2006-01-02 15:04"))
	updated := upsertDownloadSectionEntry(existing, rec.Section, rec.SavedPath, entryLine)

	if _, err := atomicWriteFromReader(downloadsPath, strings.NewReader(updated)); err != nil {
		return "", fmt.Errorf("failed writing vault downloads index: %w", err)
	}
	ensureVaultMasterIndexEntry(vaultDir)
	return downloadsPath, nil
}

func resolveMemoryVaultDir(override string) (string, error) {
	if strings.TrimSpace(override) != "" {
		return expandLocalPath(override)
	}
	if envDir := strings.TrimSpace(os.Getenv("AI_ASSISTANT_MEMORY_DIR")); envDir != "" {
		return expandLocalPath(envDir)
	}
	for _, sysJSON := range []string{"config/system.json", "not_comit/system.json", "system.json"} {
		if dir := readVaultDirFromSystemConfig(sysJSON); dir != "" {
			return expandLocalPath(dir)
		}
	}
	return expandLocalPath(filepath.Join("workspace", "Memory"))
}

func readVaultDirFromSystemConfig(sysJSON string) string {
	data, err := os.ReadFile(sysJSON)
	if err != nil {
		return ""
	}
	var cfg map[string]any
	if json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	if memDir, ok := cfg["memory_dir"].(string); ok && strings.TrimSpace(memDir) != "" {
		return memDir
	}
	if wsDir, ok := cfg["workspace_dir"].(string); ok && strings.TrimSpace(wsDir) != "" {
		return filepath.Join(wsDir, "Memory")
	}
	return ""
}

func loadExistingDownloadsMarkdown(path string) string {
	data, err := os.ReadFile(path)
	if err == nil && strings.TrimSpace(string(data)) != "" {
		return string(data)
	}
	return strings.Join([]string{
		"# Downloaded Files Index",
		"",
		"## Google Drive",
		"",
		"## Google Classroom",
		"",
		"## Gmail Attachments",
		"",
	}, "\n")
}

func formatDownloadIndexLine(rec DownloadIndexRecord, timestamp string) string {
	name := strings.TrimSpace(rec.Filename)
	if name == "" {
		name = filepath.Base(rec.SavedPath)
	}
	parts := []string{fmt.Sprintf("- [%s] **%s**", timestamp, name)}
	if strings.TrimSpace(rec.SizeHuman) != "" {
		parts[0] += fmt.Sprintf(" (%s)", rec.SizeHuman)
	}
	if strings.TrimSpace(rec.Reference) != "" {
		parts = append(parts, rec.Reference)
	}
	if strings.TrimSpace(rec.Account) != "" {
		parts = append(parts, "account: "+strings.TrimSpace(rec.Account))
	}
	parts = append(parts, fmt.Sprintf("path: `%s`", rec.SavedPath))
	return strings.Join(parts, " | ")
}

func upsertDownloadSectionEntry(doc, section, savedPath, entryLine string) string {
	lines := strings.Split(strings.ReplaceAll(doc, "\r\n", "\n"), "\n")
	header := "## " + strings.TrimSpace(section)
	filtered := removeExistingDownloadPathLine(lines, savedPath)

	secIdx := -1
	nextSecIdx := len(filtered)
	for i, line := range filtered {
		trimmed := strings.TrimSpace(line)
		if strings.EqualFold(trimmed, header) {
			secIdx = i
			continue
		}
		if secIdx >= 0 && strings.HasPrefix(trimmed, "## ") {
			nextSecIdx = i
			break
		}
	}

	if secIdx < 0 {
		out := strings.TrimRight(strings.Join(filtered, "\n"), "\n")
		return out + "\n\n" + header + "\n" + entryLine + "\n"
	}

	insertAt := nextSecIdx
	for insertAt > secIdx+1 && strings.TrimSpace(filtered[insertAt-1]) == "" {
		insertAt--
	}

	var updated []string
	updated = append(updated, filtered[:insertAt]...)
	updated = append(updated, entryLine)
	updated = append(updated, filtered[insertAt:]...)
	return strings.TrimRight(strings.Join(updated, "\n"), "\n") + "\n"
}

func removeExistingDownloadPathLine(lines []string, savedPath string) []string {
	if strings.TrimSpace(savedPath) == "" {
		return lines
	}
	marker := fmt.Sprintf("path: `%s`", savedPath)
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if strings.Contains(line, marker) {
			continue
		}
		out = append(out, line)
	}
	return out
}

func ensureVaultMasterIndexEntry(vaultDir string) {
	indexPath := filepath.Join(vaultDir, "index.md")
	data, err := os.ReadFile(indexPath)
	if err != nil {
		initial := fmt.Sprintf("# Memory Vault Index\n\n- [%s]: %s\n", downloadsVaultFilename, downloadsVaultDescription)
		_, _ = atomicWriteFromReader(indexPath, strings.NewReader(initial))
		return
	}
	content := string(data)
	tag := fmt.Sprintf("[%s]", downloadsVaultFilename)
	if strings.Contains(content, tag) {
		return
	}
	updated := strings.TrimRight(content, "\n") + fmt.Sprintf("\n- %s: %s\n", tag, downloadsVaultDescription)
	_, _ = atomicWriteFromReader(indexPath, strings.NewReader(updated))
}
