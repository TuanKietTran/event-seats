import type { Component } from "vue";
import AgendaList from "../features/events/components/AgendaList.vue";
import BoardList from "../features/events/components/BoardList.vue";
import CalendarList from "../features/events/components/CalendarList.vue";
import CoversList from "../features/events/components/CoversList.vue";
import DatebookHeader from "../features/events/components/DatebookHeader.vue";
import EventPicker from "../features/events/components/EventPicker.vue";
import EventSummaryCard from "../features/events/components/EventSummaryCard.vue";
import IndexList from "../features/events/components/IndexList.vue";
import PlateHeader from "../features/events/components/PlateHeader.vue";
import PlaybillHeader from "../features/events/components/PlaybillHeader.vue";
import PosterHeader from "../features/events/components/PosterHeader.vue";
import SceneHeader from "../features/events/components/SceneHeader.vue";
import ShowtimesList from "../features/events/components/ShowtimesList.vue";
import TicketHeader from "../features/events/components/TicketHeader.vue";
import type { LookParts } from "./look";

// Parts that differ in markup. All lists take the same props and emit
// "select"; all headers take the event. The other parts are CSS only.
export const listParts: Record<LookParts["list"], Component> = {
  rows: EventPicker,
  agenda: AgendaList,
  showtimes: ShowtimesList,
  covers: CoversList,
  calendar: CalendarList,
  board: BoardList,
  index: IndexList,
};

export const headerParts: Record<LookParts["header"], Component> = {
  plain: EventSummaryCard,
  poster: PosterHeader,
  ticket: TicketHeader,
  scene: SceneHeader,
  plate: PlateHeader,
  playbill: PlaybillHeader,
  datebook: DatebookHeader,
};
