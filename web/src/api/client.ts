import * as z from 'zod'

const TIMEOUT_MS = 15_000

export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string) {
    super(`${status} ${code}`)
    this.name = 'ApiError'
    this.status = status
    this.code = code
  }
}

/** The response does not match the agreed schema. */
export class ContractError extends Error {
  constructor(where: string, cause: unknown) {
    super(`Unexpected response from ${where}`, { cause })
    this.name = 'ContractError'
  }
}

export function parse<T extends z.ZodType>(schema: T, value: unknown, where: string): z.output<T> {
  const result = schema.safeParse(value)
  if (!result.success) throw new ContractError(where, result.error)
  return result.data
}

const ErrorBody = z.object({ code: z.string() })

async function request<T extends z.ZodType>(
  schema: T,
  path: string,
  init: RequestInit,
): Promise<z.output<T>> {
  const response = await fetch(path, init)
  const body: unknown = await response.json().catch(() => null)
  if (!response.ok) {
    const error = ErrorBody.safeParse(body)
    throw new ApiError(response.status, error.success ? error.data.code : 'unknown')
  }
  return parse(schema, body, path)
}

export const hasCode = (error: unknown, code: string) =>
  error instanceof ApiError && error.code === code

export function get<T extends z.ZodType>(schema: T, path: string, signal?: AbortSignal) {
  const timeout = AbortSignal.timeout(TIMEOUT_MS)
  return request(schema, path, { signal: signal ? AbortSignal.any([signal, timeout]) : timeout })
}

/** `key` makes a repeated request safe: the server runs it once (spec §5). */
const write =
  (method: 'POST' | 'PATCH') =>
  <T extends z.ZodType>(schema: T, path: string, body: object, key?: string) =>
    request(schema, path, {
      method,
      headers: { 'Content-Type': 'application/json', ...(key && { 'Idempotency-Key': key }) },
      body: JSON.stringify(body),
      signal: AbortSignal.timeout(TIMEOUT_MS),
    })

export const post = write('POST')
export const patch = write('PATCH')
