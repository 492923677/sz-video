// Keep the browser talking to the same-origin server by default. In development
// Vite proxies /api to the Go backend, while production can set a separate domain.
const API_BASE_URL = (import.meta.env.VITE_API_BASE_URL ?? "").replace(/\/+$/, "")

export function apiUrl(path: string) {
  return API_BASE_URL ? `${API_BASE_URL}${path}` : path
}

type RequestOptions = RequestInit & {
  quiet?: boolean
}

export async function apiRequest<T>(path: string, init?: RequestOptions) {
	const headers = new Headers(init?.headers ?? {})
	if (init?.body && !headers.has("Content-Type")) {
		headers.set("Content-Type", "application/json")
	}

	// Admin endpoints rely on cookies, so credentials are always included.
	const response = await fetch(apiUrl(path), {
		credentials: "include",
		...init,
    headers,
  })

  const isJSON = response.headers.get("content-type")?.includes("application/json")
  const payload = (isJSON ? await response.json() : null) as T

  return {
    response,
    payload,
  }
}

export function buildJSONRequest(body: unknown, init?: RequestInit): RequestInit {
  return {
    method: "POST",
    credentials: "include",
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...(init?.headers ?? {}),
    },
    body: JSON.stringify(body),
  }
}
