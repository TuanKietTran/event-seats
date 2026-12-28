import { computed, ref } from "vue";
import type { EventSummary } from "../features/events/types";
import data from "./art.json";
import { look, type LookParts } from "./look";

// Public domain pictures from the Cleveland Museum of Art's open access
// collection (CC0). The files are in public/art; art.json has the credits.
export interface Picture {
  id: string;
  title: string;
  artist: string;
  year: string;
  source: string;
  width: number;
  height: number;
  /** What must stay visible when the picture is cropped: a CSS position. */
  focus: string;
}

export const collections: Record<string, Picture[]> = data;

/** All events of the site, which is what the pictures are dealt out to. */
export const programme = ref<EventSummary[]>([]);

const groupOf = (e: EventSummary) => e.series || e.title;

// Events of one series share a picture. Groups are numbered in the order they
// were created, so a new event never changes the pictures of the others.
const places = computed(() => {
  const out = new Map<string, number>();
  for (const e of [...programme.value].sort((a, b) => a.id - b.id)) {
    if (!out.has(groupOf(e))) out.set(groupOf(e), out.size);
  }
  return out;
});

export function pictureOf(
  event: EventSummary,
  art: LookParts["art"] = look.value.art,
): Picture | null {
  const pictures = collections[art];
  if (!pictures) return null;
  return pictures[(places.value.get(groupOf(event)) ?? 0) % pictures.length];
}
