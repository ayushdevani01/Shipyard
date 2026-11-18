import { redirect } from "next/navigation";

// Bookmarks from the retired browser-token sign-in flow arrive here.
export default function LegacyAuthCallback() {
  redirect("/login");
}
