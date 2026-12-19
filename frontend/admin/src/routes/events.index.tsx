import { createFileRoute } from "@tanstack/react-router";
import { EventListPage } from "../pages/event-list";

export const Route = createFileRoute("/events/")({ component: EventListPage });
