/**
 * Every backend path the frontend calls lives here, so a wrong guess is a
 * one-line fix.
 *
 *  CONFIRMED   = named in the project brief.
 *  UNCONFIRMED = assumed from conventions. Check against your Gin router.
 */
// export const endpoints = {
//   auth: {
//     me: "/auth/me", // CONFIRMED
//     login: "/auth/login", // UNCONFIRMED
//     register: "/auth/register", // UNCONFIRMED
//     logout: "/auth/logout", // UNCONFIRMED
//   },

//   groups: {
//     mine: "/groups",
//     public: "/groups/public",
//     list: "/groups",
//     create: "/groups",
//     detail: (id: string) => `/groups/${encodeURIComponent(id)}`,
//     join: (id: string) => `/groups/${encodeURIComponent(id)}/join`,
//   },

//   rooms: {
//     list: (gid: string) => `/groups/${encodeURIComponent(gid)}/rooms`, // CONFIRMED  GET  -> {"rooms": [...]}
//     create: (gid: string) => `/groups/${encodeURIComponent(gid)}/rooms`, // CONFIRMED  POST
//     detail: (gid: string, rid: string) =>
//       `/groups/${encodeURIComponent(gid)}/rooms/${encodeURIComponent(rid)}`, // CONFIRMED  GET (adds canEnter, myRoomRole)
//   },

//   // CONFIRMED against internal/notes/handler.go
//   notes: {
//     mine: "/notes", // GET ?groupId=&q=&limit=  -> {"notes":[...]}   POST -> NoteResponse (201)
//     one: (id: string) => `/notes/${encodeURIComponent(id)}`, // PATCH -> 204
//     shared: (gid: string) => `/groups/${encodeURIComponent(gid)}/notes`, // GET -> {"notes":[...]}
//   },
// } as const;
export const endpoints = {
  auth: {
    me: "/auth/me", // CONFIRMED
    login: "/auth/login", // UNCONFIRMED
    register: "/auth/register", // UNCONFIRMED
    logout: "/auth/logout", // UNCONFIRMED
  },

  groups: {
    mine: "/groups",
    public: "/groups/public",
    list: "/groups",
    create: "/groups",
    detail: (id: string) => `/groups/${encodeURIComponent(id)}`,
    join: (id: string) => `/groups/${encodeURIComponent(id)}/join`,
  },

  rooms: {
    list: (gid: string) => `/groups/${encodeURIComponent(gid)}/rooms`, // CONFIRMED  GET  -> {"rooms": [...]}
    create: (gid: string) => `/groups/${encodeURIComponent(gid)}/rooms`, // CONFIRMED  POST
    detail: (gid: string, rid: string) =>
      `/groups/${encodeURIComponent(gid)}/rooms/${encodeURIComponent(rid)}`, // CONFIRMED  GET (adds canEnter, myRoomRole)
      program: {
        get: (gid: string, rid: string) =>
          `/groups/${encodeURIComponent(gid)}/rooms/${encodeURIComponent(rid)}/program`,
        start: (gid: string, rid: string) =>
          `/groups/${encodeURIComponent(gid)}/rooms/${encodeURIComponent(rid)}/program/start`,
        advance: (gid: string, rid: string) =>
          `/groups/${encodeURIComponent(gid)}/rooms/${encodeURIComponent(rid)}/program/advance`,
        cancel: (gid: string, rid: string) =>
          `/groups/${encodeURIComponent(gid)}/rooms/${encodeURIComponent(rid)}/program/cancel`,
        reset: (gid: string, rid: string) =>
          `/groups/${encodeURIComponent(gid)}/rooms/${encodeURIComponent(rid)}/program/reset`,
      },
  },
  

  ai: {
    providers: "/ai/providers",
    provider: (name: string) =>
      `/ai/providers/${encodeURIComponent(name)}`,
    models: (name: string) =>
      `/ai/providers/${encodeURIComponent(name)}/models`,
    verify: (name: string) =>
      `/ai/providers/${encodeURIComponent(name)}/verify`,
    preferences: "/ai/preferences",
    chat: "/ai/chat",
  },

  // PDF library (internal/library/handler.go)
  library: {
    list: (gid: string) => `/groups/${encodeURIComponent(gid)}/library`, // GET ?q=&kind=&sort=&limit=&offset= -> {"materials":[...]}   POST multipart (file,title,author,description,kind) -> 201
    one: (gid: string, id: string) =>
      `/groups/${encodeURIComponent(gid)}/library/${encodeURIComponent(id)}`, // GET -> material   PATCH -> 204   DELETE -> 204
    download: (gid: string, id: string) =>
      `/groups/${encodeURIComponent(gid)}/library/${encodeURIComponent(id)}/download`, // GET -> the PDF as an attachment
  },

  // CONFIRMED against internal/notes/handler.go
  notes: {
    mine: "/notes", // GET ?groupId=&q=&limit=  -> {"notes":[...]}   POST -> NoteResponse (201)
    one: (id: string) => `/notes/${encodeURIComponent(id)}`, // PATCH -> 204
    shared: (gid: string) => `/groups/${encodeURIComponent(gid)}/notes`, // GET -> {"notes":[...]}
  },

  // CONFIRMED against internal/chess/handler.go (":id" = group, ":gid" = game)
  chess: {
    list: (gid: string) => `/groups/${encodeURIComponent(gid)}/chess/games`, // GET ?roomId= -> {"games":[...]}   POST -> state (201)
    game: (gid: string, id: string) =>
      `/groups/${encodeURIComponent(gid)}/chess/games/${encodeURIComponent(id)}`, // GET -> state
    action: (gid: string, id: string, a: string) =>
      `/groups/${encodeURIComponent(gid)}/chess/games/${encodeURIComponent(id)}/${a}`, // POST join|cancel|move|timeout|resign|draw/offer|draw/accept|draw/decline
  },
} as const;





// /**
//  * Every backend path the frontend calls lives here, so a wrong guess is a
//  * one-line fix.
//  *
//  *  CONFIRMED   = named in the project brief.
//  *  UNCONFIRMED = assumed from conventions. Check against your Gin router.
//  */
// export const endpoints = {
//   auth: {
//     me: "/auth/me", // CONFIRMED
//     login: "/auth/login", // UNCONFIRMED
//     register: "/auth/register", // UNCONFIRMED
//     logout: "/auth/logout", // UNCONFIRMED
//   },
 
//   groups: {
//     mine: "/groups",
//     public: "/groups/public",
//     list: "/groups",
//     create: "/groups",
  
//     detail: (id: string) =>
//       `/groups/${encodeURIComponent(id)}`,
  
//     join: (id: string) =>
//       `/groups/${encodeURIComponent(id)}/join`,
//   },

//   rooms: {
//       list: (gid: string) => `/groups/${encodeURIComponent(gid)}/rooms`, // CONFIRMED  GET  -> {"rooms": [...]}
//       create: (gid: string) => `/groups/${encodeURIComponent(gid)}/rooms`, // CONFIRMED  POST
//       detail: (gid: string, rid: string) =>
//       `/groups/${encodeURIComponent(gid)}/rooms/${encodeURIComponent(rid)}`, // CONFIRMED  GET (adds canEnter, myRoomRole)
//       ai: {
//         ask: "/ai/ask", // UNCONFIRMED: the route you'll add on the backend
//       },
//   },

//   ai: {
//     ask: "/ai/ask", 
//   },

// } as const;



