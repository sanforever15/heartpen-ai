import { createRoot } from 'react-dom/client'
import './styles.css'
import App from './App'
import { AppProvider } from './store'
import { DesktopProvider } from './DesktopProvider'
import { api } from './desktop'

const Provider = api ? DesktopProvider : AppProvider
createRoot(document.getElementById('root')!).render(
  !api && ((window as any).runtime || location.protocol === 'wails:') ?
    <p role="alert">桌面服务未启动，请重新打开应用。</p> :
    <Provider><App /></Provider>,
)
