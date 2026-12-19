import { createFileRoute } from "@tanstack/react-router";
import { EventCreatePage } from "../pages/event-create";

export const Route = createFileRoute("/events/create")({ component: EventCreatePage });
