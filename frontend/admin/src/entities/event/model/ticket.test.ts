import { describe, expect, it } from "vitest";
import { validateTicketInput, type TicketTypeInput } from "./ticket";

const ticket: TicketTypeInput = {
  name: "一般",
  capacity: 10,
  registration_starts_at: null,
  registration_ends_at: null,
};

describe("validateTicketInput", () => {
  it("accepts a named ticket with a non-negative capacity", () => {
    expect(validateTicketInput(ticket)).toEqual({});
  });

  it.each([
    [" ", "種別名を入力してください"],
    ["a".repeat(201), "種別名は200文字以内で入力してください"],
  ])("rejects the name %j", (name, message) => {
    expect(validateTicketInput({ ...ticket, name })).toEqual({ name: message });
  });

  // 絵文字（サロゲートペア）は UTF-16 では 2 つと数えるが、backend と同じく 1 文字と数える。
  it.each([
    ["200 emoji", "😀".repeat(200)],
    ["200 mixed characters", "あ😀a".repeat(66) + "𠮷𠮷"],
  ])("accepts a name of exactly 200 characters: %s", (_, name) => {
    expect([...name]).toHaveLength(200);
    expect(validateTicketInput({ ...ticket, name })).toEqual({});
  });

  it.each([
    ["", "種別名を入力してください"],
    ["😀".repeat(201), "種別名は200文字以内で入力してください"],
  ])("rejects the name %j", (name, message) => {
    expect(validateTicketInput({ ...ticket, name })).toEqual({ name: message });
  });

  it.each([Number.NaN, -1, 1.5])("rejects the capacity %d", (capacity) => {
    expect(validateTicketInput({ ...ticket, capacity })).toEqual({
      capacity: "定員は0以上の整数で入力してください",
    });
  });

  it("rejects a capacity below the reserved count", () => {
    expect(validateTicketInput({ ...ticket, capacity: 2 }, 3)).toEqual({
      capacity: "申込済み数（3件）を下回る定員には変更できません",
    });
  });

  it("rejects a registration end not after its start", () => {
    expect(
      validateTicketInput({
        ...ticket,
        registration_starts_at: "2027-05-01T01:00:00.000Z",
        registration_ends_at: "2027-05-01T01:00:00.000Z",
      }),
    ).toEqual({ registrationEndsAt: "受付終了日時は受付開始日時より後にしてください" });
  });
});
