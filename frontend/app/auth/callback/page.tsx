import { redirect } from "next/navigation";

// Compatibility for bookmarks from the retired browser-token sign-in flow.
export default function LegacyAuthCallback() {
  redirect("/");
}
