import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { MotionConfig } from "motion/react";
import "@fontsource-variable/geist";
import "@fontsource-variable/geist-mono";
import "./app/globals.css";
import { HeroHeader } from "./components/header";
import { ThemeProvider } from "./components/theme-provider";
import App from "./App";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem>
      <MotionConfig reducedMotion="user">
        <HeroHeader />
        <App />
      </MotionConfig>
    </ThemeProvider>
  </StrictMode>,
);
