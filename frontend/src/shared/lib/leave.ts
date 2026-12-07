/** Leaves the app for another site's page (the payment provider's), as a full navigation. Tests mock this module. */
export function leaveTo(url: string) {
  window.location.assign(url)
}
