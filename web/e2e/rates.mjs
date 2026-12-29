// A Frankfurter just enough for kipitspend on this machine: 1 PLN is 0.25 EUR on any day but in December 2025 (0.2), and
// it knows no other pair, so the other tests' currencies have no rate.
// Usage: node e2e/rates.mjs <port>
import { createServer } from "node:http";

createServer((req, res) => {
  const q = new URL(req.url, "http://localhost").searchParams;
  if (q.get("base") !== "PLN" || q.get("quotes") !== "EUR") return res.writeHead(404).end();
  const rate = (date) => ({ date, base: "PLN", quote: "EUR", rate: date.startsWith("2025-12") ? 0.2 : 0.25 });
  res.setHeader("Content-Type", "application/json");
  // The period's first and last days are enough of them.
  res.end(JSON.stringify([...new Set([q.get("from"), q.get("to")])].map(rate)));
}).listen(Number(process.argv[2]), "127.0.0.1");
