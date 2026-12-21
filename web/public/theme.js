// The home page's theme before its first paint: the one picked in the app (next-themes' key), else the system's.
// A file of its own because the CSP refuses inline scripts.
try {
  const theme = localStorage.getItem("theme");
  if (theme === "dark" || (theme !== "light" && matchMedia("(prefers-color-scheme: dark)").matches))
    document.documentElement.classList.add("dark");
} catch {
  // Storage blocked: light.
}
