declare module "main" {
  export function start(): I32;
  export function stop(): I32;
  export function ui(): I32;
  export function merge(): I32;
}

declare module "extism:host" {
  interface user {
    cv(ptr: I64): I64;
  }
}
