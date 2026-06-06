import React from 'react';
import ReactDOM from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import { StatusProvider } from './context/Status';
import { AuthProvider } from './context/Auth';
import Header from './components/Header';
import Footer from './components/Footer';
import App from './App';
import { ToastContainer } from 'react-toastify';
import 'react-toastify/dist/ReactToastify.css';
import 'semantic-ui-css/semantic.min.css';
import './index.css';
import './i18n';

ReactDOM.createRoot(document.getElementById('root')).render(
  <React.StrictMode>
    <StatusProvider>
      <AuthProvider>
        <BrowserRouter>
          <Header />
          <div className='main-content'>
            <App />
          </div>
          <ToastContainer />
          <Footer />
        </BrowserRouter>
      </AuthProvider>
    </StatusProvider>
  </React.StrictMode>
);
