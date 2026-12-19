import { formatJST } from "../../../shared/lib/datetime";

export function formatCheckedInAt(value: string) {
  const normalized = /Z$|[+-]\d\d:\d\d$/.test(value) ? value : `${value.replace(" ", "T")}Z`;
  return formatJST(normalized, "medium");
}
