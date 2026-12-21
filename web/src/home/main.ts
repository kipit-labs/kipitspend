import "./home.css";

// Built, the markup is prerendered into home.html; the dev server serves the bare template (/home.html): rendered here.
if (import.meta.env.DEV) await import("./dev");
