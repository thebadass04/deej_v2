import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import "./style.css";

// Anything dropped outside a slider would otherwise replace the whole page.
for (const type of ["dragover", "drop"]) addEventListener(type, (e) => e.preventDefault());

createRoot(document.getElementById("root")!).render(<StrictMode><App /></StrictMode>);
