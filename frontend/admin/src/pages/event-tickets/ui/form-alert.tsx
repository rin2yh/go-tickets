import { Alert } from "@go-tickets/ui/components/alert";

/** 項目に結び付かないエラーを、そのフォームの上に出す。 */
export function FormAlert({ message }: { message: string }) {
  if (!message) return null;
  return <Alert variant="destructive">{message}</Alert>;
}
