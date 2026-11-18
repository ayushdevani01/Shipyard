import Link from "next/link";
import { BrandMark } from "@/components/BrandMark";

export default function NotFound() {
  return (
    <main className="route-notice">
      <BrandMark size={42} />
      <p className="route-status">404</p>
      <h1>Page not found.</h1>
      <p>Check the address or return to Shipyard.</p>
      <Link href="/">Go to homepage <span aria-hidden="true">↗</span></Link>
    </main>
  );
}
