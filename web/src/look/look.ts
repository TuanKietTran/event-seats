import { computed, ref, watchEffect } from "vue";

// A look is a page template made of smaller ones: each part names a variant
// this app ships. The API checks the same lists (registration/looks.go).
export const PARTS = {
  theme: { graphite: "Graphite", velvet: "Velvet", exit: "Exit sign", clay: "Clay" },
  type: { sans: "Sans", serif: "Serif", condensed: "Condensed", workshop: "Workshop" },
  corners: { soft: "Soft", square: "Square", round: "Round" },
  layout: { rail: "List at the side", stage: "Event first, list below", marquee: "List on top" },
  list: { rows: "Rows with counts", agenda: "Agenda by date", showtimes: "Showtimes by film" },
  header: { plain: "Plain", poster: "Poster", ticket: "Ticket" },
  seats: { chairs: "Chairs", dots: "Dots", blocks: "Blocks" },
  booking: { dialog: "Dialog", drawer: "Drawer at the side" },
  flow: { steps: "One step at a time", page: "All on one page" },
} as const;

export type PartName = keyof typeof PARTS;
export type LookParts = { [P in PartName]: keyof (typeof PARTS)[P] & string };

export interface Look extends LookParts {
  key: string;
  name: string;
  builtin: boolean;
  /** "#rrggbb" instead of the theme's own, or "". */
  accent: string;
}

const HOUSE: Look = {
  key: "house", name: "House", builtin: true, accent: "",
  theme: "graphite", type: "sans", corners: "soft",
  layout: "rail", list: "rows",
  header: "plain", seats: "chairs", booking: "dialog", flow: "steps",
};

export const looks = ref<Look[]>([HOUSE]);
/** Key of the site's look; "" is the standard one. */
export const siteLookKey = ref("");
/** Key of the shown event's own look, if any. */
export const eventLookKey = ref("");

/** An unsaved look from ?look=, which the editor's preview uses. */
const preview = readPreview();

function readPreview(): Look | null {
  const raw = new URLSearchParams(window.location.search).get("look");
  if (!raw) return null;
  try {
    const given = JSON.parse(raw) as Record<string, unknown>;
    const look: Record<string, unknown> = { ...HOUSE };
    for (const part of Object.keys(PARTS) as PartName[]) {
      const value = given[part];
      if (typeof value === "string" && Object.hasOwn(PARTS[part], value)) {
        look[part] = value;
      }
    }
    if (typeof given.accent === "string" && /^#[0-9a-f]{6}$/i.test(given.accent)) {
      look.accent = given.accent;
    }
    return look as unknown as Look;
  } catch {
    return null;
  }
}

function find(key: string): Look | undefined {
  return looks.value.find((l) => l.key === key);
}

/**
 * What the page shows. An event may bring its own theme, header, seats and
 * booking; the page layout always stays the site's.
 */
export const look = computed<Look>(() => {
  if (preview) return preview;
  const site = find(siteLookKey.value) ?? HOUSE;
  const event = find(eventLookKey.value);
  return event ? { ...event, layout: site.layout, list: site.list } : site;
});

/** Black or white, whichever reads better on the accent. */
function inkOn(hex: string): string {
  const [r, g, b] = [1, 3, 5].map((i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  const light = 0.2126 * r + 0.7152 * g + 0.0722 * b;
  return light > 0.18 ? "#141210" : "#ffffff";
}

/** Keeps <html> in step with the look. looks.css does the rest. */
export function applyLook(): void {
  watchEffect(() => {
    const root = document.documentElement;
    const { theme, type, corners, seats, booking, accent } = look.value;
    Object.assign(root.dataset, { theme, type, corners, seats, booking });
    if (accent) {
      root.style.setProperty("--lamp", accent);
      root.style.setProperty("--lamp-ink", inkOn(accent));
    } else {
      root.style.removeProperty("--lamp");
      root.style.removeProperty("--lamp-ink");
    }
    document
      .querySelector('meta[name="theme-color"]')
      ?.setAttribute("content", getComputedStyle(root).getPropertyValue("--bg").trim());
  });
}
