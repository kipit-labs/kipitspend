import { demo } from "@kipit-labs/kipitidy/demo-vite";
import { mergeConfig } from "vite";

import app from "./vite.config";

export default mergeConfig(app, {
  plugins: [demo({ id: "kipitspend", icon: "/icon.svg", light: { ink: "#1c2410", bar: "#3f6212" }, dark: { ink: "#fafafa", bar: "#a3e635" } })],
});
