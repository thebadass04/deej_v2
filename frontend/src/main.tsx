import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import App from "./App";
import "./style.css";

// Anything dropped outside a slider would otherwise replace the whole page.
for (const type of ["dragover", "drop"]) addEventListener(type, (e) => e.preventDefault());

// The window has blurred glass behind it, so the page can be see-through.
if (location.search === "?glass") document.documentElement.classList.add("glass");

createRoot(document.getElementById("root")!).render(<StrictMode><App /></StrictMode>);
