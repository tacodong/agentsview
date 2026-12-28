import type { FleetSession } from "../../api/fleet.js";

/** Where a session sits on the Fleet page. */
export type FleetGroup = "needs" | "active" | "finished";

const GROUP_ORDER: FleetGroup[] = ["needs", "active", "finished"];

/** A session needs its user when Needs Attention flags anything but a
 * finished turn; it is active while it wrote within the last ten minutes;
 * everything else has finished or gone quiet. */
export function fleetGroup(session: FleetSession): FleetGroup {
  if (session.attention && session.attention !== "finished") return "needs";
  if (session.status === "working" || session.status === "idle") return "active";
  return "finished";
}

/** Sessions by group, most urgent group first, newest activity first. */
export function groupFleetSessions(
  sessions: FleetSession[],
): { group: FleetGroup; sessions: FleetSession[] }[] {
  return GROUP_ORDER.map((group) => ({
    group,
    sessions: sessions
      .filter((s) => fleetGroup(s) === group)
      .sort((a, b) => b.last_activity.localeCompare(a.last_activity)),
  })).filter((g) => g.sessions.length > 0);
}
