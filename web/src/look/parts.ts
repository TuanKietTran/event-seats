import type { Component } from "vue";
import AgendaList from "../features/events/components/AgendaList.vue";
import EventPicker from "../features/events/components/EventPicker.vue";
import EventSummaryCard from "../features/events/components/EventSummaryCard.vue";
import PosterHeader from "../features/events/components/PosterHeader.vue";
import ShowtimesList from "../features/events/components/ShowtimesList.vue";
import TicketHeader from "../features/events/components/TicketHeader.vue";
import type { LookParts } from "./look";

// Parts that differ in markup. All lists take the same props and emit
// "select"; all headers take the event. The other parts are CSS only.
export const listParts: Record<LookParts["list"], Component> = {
  rows: EventPicker,
  agenda: AgendaList,
  showtimes: ShowtimesList,
};

export const headerParts: Record<LookParts["header"], Component> = {
  plain: EventSummaryCard,
  poster: PosterHeader,
  ticket: TicketHeader,
};
