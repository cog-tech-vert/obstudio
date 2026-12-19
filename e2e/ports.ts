export const host = "127.0.0.1";
export const restPort = process.env.E2E_OBSTUDIO_PORT ?? "27900";
export const otlpHttpPort = process.env.E2E_OTLP_HTTP_PORT ?? "24318";
export const otlpGrpcPort = process.env.E2E_OTLP_GRPC_PORT ?? "24317";
export const baseURL = `http://${host}:${restPort}`;
export const otlpURL = `http://${host}:${otlpHttpPort}`;
