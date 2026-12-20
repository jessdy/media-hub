import React from 'react'
import ReactDOM from 'react-dom/client'
import { config } from '@fortawesome/fontawesome-svg-core'
import { Toaster } from '@/components/ui/sonner'
import App from './App'
import '@fortawesome/fontawesome-svg-core/styles.css'
import './index.css'

config.autoAddCss = false

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <App />
    <Toaster richColors position="top-right" />
  </React.StrictMode>,
)
