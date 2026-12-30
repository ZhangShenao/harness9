import React from "react";
import ReactDOM from "react-dom/client";
import App from "./App";
import { captureAPITokenFromURL } from "./lib/auth";
import "./styles.css";

captureAPITokenFromURL();

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
