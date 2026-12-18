import { ClientResponseError, type SendOptions } from "pocketbase";

import { getPocketBase } from "@/repository/_pocketbase";

const pb = getPocketBase();

export type HttpMethod = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

export type RequestOptions = Pick<SendOptions, "body" | "headers" | "requestKey"> & {
  url: string;
  method?: HttpMethod;
};

/**
 * Shared PocketBase transport for custom JSON API endpoints. Callers receive
 * the raw response envelope so they can map their own error contract.
 */
export async function send<T = any>({ url, method = "GET", headers, body, ...opts }: RequestOptions): Promise<T> {
  const init: SendOptions = { method, ...opts };
  if (headers) {
    init.headers = headers;
  }
  if (body !== undefined) {
    init.body = body;
    init.headers = { "Content-Type": "application/json", ...headers };
  }
  return pb.send<T>(url, init);
}

type Options = Pick<SendOptions, "body" | "headers"> & {
  url: string;
};

export async function get<T = any>({ url, ...opts }: Options) {
  const resp = await send<BaseResponse<T>>({ url, ...opts, method: "GET" });

  if (resp.code != 0) {
    throw new ClientResponseError({ status: resp.code, response: resp, data: {} });
  }

  return resp;
}

export async function post<T = any>({ url, headers, ...opts }: Options) {
  const resp = await send<BaseResponse<T>>({
    url,
    ...opts,
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      ...headers,
    },
  });

  if (resp.code != 0) {
    throw new ClientResponseError({ status: resp.code, response: resp, data: {} });
  }

  return resp;
}
