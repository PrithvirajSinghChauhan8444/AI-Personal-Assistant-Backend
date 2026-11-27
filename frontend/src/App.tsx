import React from 'react';
import { AppShell } from './components/layout/AppShell';
import { WorkspaceProvider } from './state/WorkspaceContext';

export const App: React.FC = () => {
  return (
    <WorkspaceProvider>
      <AppShell />
    </WorkspaceProvider>
  );
};

export default App;
