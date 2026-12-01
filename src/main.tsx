import React from 'react';
import ReactDOM from 'react-dom/client';
import './index.css';
import App from './App';
import AdminPage from './components/AdminPage';
import { ParaWalletProvider } from './wallet/ParaWalletProvider';

const rootElement = document.getElementById('root');
if (!rootElement) {
  throw new Error("Could not find root element to mount to");
}

const pathname = window.location.pathname.replace(/\/+$/, '');
// /admin（含子路径部署的 /repo/admin）或 ?admin=1；管理页不加载面试应用与钱包
const isAdminPage =
  pathname.endsWith('/admin') || new URLSearchParams(window.location.search).has('admin');

const root = ReactDOM.createRoot(rootElement);
root.render(
  <React.StrictMode>
    {isAdminPage ? (
      <AdminPage />
    ) : (
      <ParaWalletProvider>
        <App />
      </ParaWalletProvider>
    )}
  </React.StrictMode>
);
