import AboutSection from "./components/about";
import ContactSection from "./components/contact";
import FooterSection from "./components/footer";
import HeroSection from "./components/sections/home/hero-section";
import PortfolioSection from "./components/sections/home/portfolio-section";
import ServicesSection from "./components/sections/home/services-2";
import StatsSection from "./components/sections/home/stats";
import Testimonials from "./components/testimonials";

export default function App() {
  return (
    <>
      <main id="top" className="min-h-screen">
        <HeroSection />
        <AboutSection />
        <ServicesSection />
        <PortfolioSection />
        <StatsSection />
        <Testimonials />
        <ContactSection />
      </main>
      <FooterSection />
    </>
  );
}
