import AuthForm from "@/components/AuthForm";

export const dynamic = "force-dynamic";

export default function LoginPage() {
  return <AuthForm mode="login" siteKey={process.env.TURNSTILE_SITE_KEY} />;
}
