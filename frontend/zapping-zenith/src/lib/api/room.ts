// import { api } from "./client";
// import { endpoints } from "./endpoints";

// /** Matches rooms/dto.go exactly. */
// export type RoomAccess = "group" | "restricted";
// export type RoomRole = "member" | "host";




// export type ProgramPhase = "focus" | "break";
// export type ProgramStatus = "draft" | "running" | "completed" | "cancelled";

// export interface Room {
//   id: string;
//   groupId: string;
//   name: string;
//   description: string;
//   access: RoomAccess;
//   capacity?: number;
//   archivedAt?: string;
//   createdBy: string;
//   createdAt: string;
//   updatedAt: string;
//   /** Only on single-room reads (GET /groups/:id/rooms/:rid): */
//   groupName?: string;
//   myRoomRole?: RoomRole;
//   canEnter?: boolean;
// }


// export interface RoomProgram {
//   id: string;
//   roomId: string;
//   totalRounds: number;
//   focusSeconds: number;
//   breakSeconds: number;
//   currentRound: number;
//   currentPhase: ProgramPhase;
//   status: ProgramStatus;
//   phaseStartedAt?: string;
//   phaseEndsAt?: string;
//   startedBy?: string;
//   createdAt: string;
//   updatedAt: string;
// }

// export interface CreateRoomInput {
//   name: string; // 1..100
//   description: string; // 0..2000
//   access: RoomAccess;
//   capacity?: number; // 1..1000
// }

// export interface ListRoomsOptions {
//   includeArchived?: boolean;
//   access?: RoomAccess;
//   search?: string;
//   limit?: number; // 1..200 (backend default 50)
//   offset?: number;
// }


// export const programsApi = {
//   get: (groupId: string, roomId: string) =>
//     client<RoomProgram>(`/groups/${groupId}/rooms/${roomId}/program`),
//   start: (groupId: string, roomId: string) =>
//     client<RoomProgram>(`/groups/${groupId}/rooms/${roomId}/program/start`, { method: "POST" }),
//   advance: (groupId: string, roomId: string) =>
//     client<RoomProgram>(`/groups/${groupId}/rooms/${roomId}/program/advance`, { method: "POST" }),
//   cancel: (groupId: string, roomId: string) =>
//     client<RoomProgram>(`/groups/${groupId}/rooms/${roomId}/program/cancel`, { method: "POST" }),
//   reset: (groupId: string, roomId: string) =>
//     client<RoomProgram>(`/groups/${groupId}/rooms/${roomId}/program/reset`, { method: "POST" }),
// };

// export const roomsApi = {
//   list: async (groupId: string, o: ListRoomsOptions = {}): Promise<Room[]> => {
//     const p = new URLSearchParams();
//     if (o.includeArchived) p.set("includeArchived", "true");
//     if (o.access) p.set("access", o.access);
//     if (o.search) p.set("search", o.search);
//     if (o.limit) p.set("limit", String(o.limit));
//     if (o.offset) p.set("offset", String(o.offset));
//     const qs = p.toString();
//     const res = await api.get<{ rooms: Room[] }>(`${endpoints.rooms.list(groupId)}${qs ? `?${qs}` : ""}`);
//     return res.rooms ?? [];
//   },
//   /** Single read: the only call that returns canEnter and myRoomRole. */
//   get: (groupId: string, roomId: string) => api.get<Room>(endpoints.rooms.detail(groupId, roomId)),
//   create: (groupId: string, input: CreateRoomInput) => api.post<Room>(endpoints.rooms.create(groupId), input),
// };



import { api } from "./client";
import { endpoints } from "./endpoints";

/** Matches rooms/dto.go exactly. */
export type RoomAccess = "group" | "restricted";
export type RoomRole = "member" | "host";

export type ProgramPhase = "focus" | "break";
export type ProgramStatus = "draft" | "running" | "completed" | "cancelled";

export interface ProgramConfig {
  totalRounds: number;   // 1..20
  focusSeconds: number;  // 60..14400
  breakSeconds: number;  // 0..3600
}

export interface Room {
  id: string;
  groupId: string;
  name: string;
  description: string;
  access: RoomAccess;
  capacity?: number;
  archivedAt?: string;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  groupName?: string;
  myRoomRole?: RoomRole;
  canEnter?: boolean;
  program?: RoomProgram; // present when the room has a Pomodoro program
}

export interface RoomProgram {
  id: string;
  roomId: string;
  totalRounds: number;
  focusSeconds: number;
  breakSeconds: number;
  currentRound: number;
  currentPhase: ProgramPhase;
  status: ProgramStatus;
  phaseStartedAt?: string;
  phaseEndsAt?: string;
  startedBy?: string;
  createdAt: string;
  updatedAt: string;
}

export interface CreateRoomInput {
  name: string;          // 1..100
  description: string;   // 0..2000
  access: RoomAccess;
  capacity?: number;     // 1..1000
  program?: ProgramConfig;
}

export interface ListRoomsOptions {
  includeArchived?: boolean;
  access?: RoomAccess;
  search?: string;
  limit?: number;
  offset?: number;
}

/** Pomodoro program endpoints for a room. */
export const programsApi = {
  get: (groupId: string, roomId: string) =>
    api.get<RoomProgram>(endpoints.rooms.program.get(groupId, roomId)),
  start: (groupId: string, roomId: string) =>
    api.post<RoomProgram>(endpoints.rooms.program.start(groupId, roomId), {}),
  advance: (groupId: string, roomId: string) =>
    api.post<RoomProgram>(endpoints.rooms.program.advance(groupId, roomId), {}),
  cancel: (groupId: string, roomId: string) =>
    api.post<RoomProgram>(endpoints.rooms.program.cancel(groupId, roomId), {}),
  reset: (groupId: string, roomId: string) =>
    api.post<RoomProgram>(endpoints.rooms.program.reset(groupId, roomId), {}),
};

export const roomsApi = {
  list: async (groupId: string, o: ListRoomsOptions = {}): Promise<Room[]> => {
    const p = new URLSearchParams();
    if (o.includeArchived) p.set("includeArchived", "true");
    if (o.access) p.set("access", o.access);
    if (o.search) p.set("search", o.search);
    if (o.limit) p.set("limit", String(o.limit));
    if (o.offset) p.set("offset", String(o.offset));
    const qs = p.toString();
    const res = await api.get<{ rooms: Room[] }>(
      `${endpoints.rooms.list(groupId)}${qs ? `?${qs}` : ""}`,
    );
    return res.rooms ?? [];
  },
  get: (groupId: string, roomId: string) =>
    api.get<Room>(endpoints.rooms.detail(groupId, roomId)),
  create: (groupId: string, input: CreateRoomInput) =>
    api.post<Room>(endpoints.rooms.create(groupId), input),
};



