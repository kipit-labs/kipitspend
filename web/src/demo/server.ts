// The demo's server: kipitspend's own, built for WebAssembly (make demo), in a worker so the page stays smooth.
import { memoryFiles } from "@kipit-labs/kipitidy/demo-files";
import { answerPage, compile, startServer } from "@kipit-labs/kipitidy/demo-worker";

import program from "./gen/server.bin?url";
import runtime from "./gen/wasm_exec.js?url";

const env = {
  KIPITSPEND_APP_URL: location.origin,
  KIPITSPEND_DATA_DIR: "/data",
  KIPITSPEND_SETUP_TOKEN: "demo",
  KIPITSPEND_RATES_URL: "off",
  KIPITSPEND_ADMIN_MFA: "false", // the admin pages without a second factor to set up
};
answerPage(startServer({ program: compile(program), runtime, env, files: memoryFiles() }).then(([handle]) => handle));
