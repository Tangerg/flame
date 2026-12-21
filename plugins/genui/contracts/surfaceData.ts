export const OPERATION_RESULTS_PATH = "/data/operations";

export function operationResultPath(id: string): string {
  return `${OPERATION_RESULTS_PATH}/${id}`;
}
