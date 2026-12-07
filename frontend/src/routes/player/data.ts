
// The sports the player pages know.

export const sportKeys = ['football', 'basketball', 'tennis', 'handball', 'volleyball', 'iceHockey', 'esports', 'boxing', 'cricket', 'americanFootball'] as const
export type SportKey = (typeof sportKeys)[number]

