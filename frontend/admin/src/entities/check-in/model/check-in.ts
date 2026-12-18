export interface Attendee {
  registration_id: number;
  name: string;
  ticket_type_id: number;
  ticket_name: string;
  checked_in_at: string | null;
}

export interface CheckInPage {
  items: Attendee[];
  total: number;
  active: number;
  checked_in: number;
}

export interface CheckInState {
  registration_id: number;
  checked_in_at: string | null;
}

export type CheckInAction = "check-in" | "undo";

export type CheckInMethod = "manual" | "qr";

export interface ResolvedCheckInToken {
  registration_id: number;
  name: string;
  ticket_name: string;
  checked_in_at: string | null;
}
