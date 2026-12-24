import { clearCache } from "./cache.js";

export async function logoutUser() {
    clearCache();
    window.location.replace("/auth/logout");
}
