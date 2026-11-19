import { redirect } from "next/navigation";
import { Landing } from "@/components/Landing";
import "./landing.css";

type HomeSearchParams = Promise<{ auth_error?: string | string[] }>;

export default async function HomePage({ searchParams }: { searchParams: HomeSearchParams }) {
  const { auth_error: authError } = await searchParams;
  const message = Array.isArray(authError) ? authError[0] : authError;
  if (message) redirect("/login?auth_error=" + encodeURIComponent(message));
  return <Landing />;
}
