/**
 * fromOurServer reports whether a response came from the loyalty service, which marks every answer
 * with X-Request-ID. A refusal without it came from something in between, such as a codespace's
 * private address asking for a GitHub sign-in, and says nothing about the till key.
 */
export function fromOurServer(res: Response): boolean {
  return res.headers.has('X-Request-ID')
}

/** UNREACHABLE explains a failed request when the server itself did not answer. */
export const UNREACHABLE =
  'Could not reach the server. Check the network. In a codespace, make sure it is running, then open /health on this address once to sign in again, and try again.'
