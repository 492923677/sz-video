import React from "react"
import ReactDOM from "react-dom/client"
import { BrowserRouter } from "react-router-dom"
import { Toaster } from "sonner"

import App from "./App"
import { AuthProvider } from "@/components/auth-provider"
import "./styles.css"

const APP_BASE =
  (import.meta.env.VITE_APP_BASE ?? "/").replace(/\/+$/, "") || "/"

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <BrowserRouter basename={APP_BASE === "/" ? undefined : APP_BASE}>
      <AuthProvider>
        <App />
        <Toaster richColors position="top-right" />
      </AuthProvider>
    </BrowserRouter>
  </React.StrictMode>
)
