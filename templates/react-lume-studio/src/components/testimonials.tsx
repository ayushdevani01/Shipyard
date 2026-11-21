import { Avatar, AvatarFallback } from "@/components/ui/avatar";
import { Card, CardContent } from "@/components/ui/card";
import { ScrollView } from "./scroll-view";

const examples = [
  {
    name: "Mara Vale",
    initials: "MV",
    role: "Founder, Framewell",
    quote: "Lume took the ideas we’d been circling for months and gave them a clear visual direction. We came away with an identity our team could actually use.",
    className: "sm:col-span-2 lg:row-span-2",
  },
  {
    name: "Jon Bell",
    initials: "JB",
    role: "Product lead, Northform",
    quote: "They made the work easy to follow. Every review brought us a little closer to the site we wanted.",
    className: "md:col-span-2",
  },
  {
    name: "Sylvie Reed",
    initials: "SR",
    role: "Editor, Fieldnote",
    quote: "The new layout gives our stories room to breathe.",
  },
  {
    name: "Ari Chen",
    initials: "AC",
    role: "Founder, Tideworks",
    quote: "The handoff was clear, and the team could make updates on day one.",
  },
];

export default function Testimonials() {
  return (
    <section className="py-16 md:py-32" id="testimonials">
      <div className="mx-auto max-w-6xl space-y-8 px-6 md:space-y-16">
        <ScrollView>
          <div className="mx-auto max-w-xl space-y-4 text-center">
            <h2 className="text-4xl font-medium lg:text-5xl">Testimonials</h2>
            <p className="text-muted-foreground">Sample client quotes.</p>
          </div>
        </ScrollView>
        <ScrollView delay={0.2}>
          <div className="grid gap-4 sm:grid-cols-2 md:grid-cols-4 lg:grid-rows-2">
            {examples.map(({ name, initials, role, quote, className }) => (
              <Card key={name} className={className}>
                <CardContent className="h-full pt-6">
                  <blockquote className="flex h-full flex-col justify-between gap-6">
                    <p className="text-lg font-medium">{quote}</p>
                    <footer className="flex items-center gap-3">
                      <Avatar className="size-10"><AvatarFallback>{initials}</AvatarFallback></Avatar>
                      <div>
                        <cite className="text-sm font-medium not-italic">{name}</cite>
                        <span className="text-muted-foreground block text-sm">{role}</span>
                      </div>
                    </footer>
                  </blockquote>
                </CardContent>
              </Card>
            ))}
          </div>
        </ScrollView>
      </div>
    </section>
  );
}
