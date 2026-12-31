/** A request handed to the demo's server, and its answer. */
export type Ask = { method: string; url: string; headers: [string, string][]; body: ArrayBuffer };
export type Answer = { status: number; headers: [string, string][]; body: Uint8Array<ArrayBuffer> };
