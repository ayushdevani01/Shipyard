import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig(({ command }) => ({
  plugins: [react()],
  base: command === "serve" ? process.env.SHIPYARD_PREVIEW_BASE_PATH || "/" : "/",
}));
