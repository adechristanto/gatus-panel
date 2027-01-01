const sleep = (ms) => new Promise(resolve => setTimeout(resolve, ms))

export class ApiError extends Error {
  constructor(message, status) {
    super(message)
    this.status = status
  }
}

/**
 * Calls the API of the panel. Gatus stops answering for a second or two while it applies a change, so reads are retried.
 */
export async function api(method, path, body) {
  const attempts = method === 'GET' ? 8 : 1
  for (let attempt = 1; ; attempt++) {
    let response
    try {
      response = await fetch(`/api/panel${path}`, {
        method,
        credentials: 'include',
        headers: { 'Content-Type': 'application/json', 'X-Gatus-Panel': '1' },
        body: body === undefined ? undefined : JSON.stringify(body)
      })
    } catch (error) {
      if (attempt < attempts) {
        await sleep(1000)
        continue
      }
      throw new ApiError('Gatus did not answer. It may still be applying the last change, try again in a few seconds.', 0)
    }
    if (response.status === 204) {
      return null
    }
    const data = await response.json().catch(() => ({}))
    if (!response.ok) {
      throw new ApiError(data.error || `Unexpected answer (${response.status})`, response.status)
    }
    return data
  }
}

/** Waits until Gatus has most likely picked up a change */
export const waitForReload = () => sleep(1800)
