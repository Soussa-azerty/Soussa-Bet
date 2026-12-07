/** Keeps a left-to-right token (phone number, IP, masked digits) in order inside right-to-left text. */
export const ltr = (text: string) => `⁦${text}⁩`
