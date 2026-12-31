import {
  Baby,
  Banknote,
  Bike,
  BookOpen,
  Briefcase,
  Bus,
  Car,
  CircleEllipsis,
  Coffee,
  CreditCard,
  Dumbbell,
  Fuel,
  Gamepad2,
  Gift,
  GraduationCap,
  HandCoins,
  HeartPulse,
  House,
  Landmark,
  Laptop,
  type LucideIcon,
  Music,
  PartyPopper,
  PawPrint,
  PiggyBank,
  Plane,
  Receipt,
  Shirt,
  ShoppingBag,
  ShoppingCart,
  Smartphone,
  Sparkles,
  TrendingUp,
  Undo2,
  Utensils,
  Wifi,
  Ticket,
  Wallet,
  Wrench,
} from "lucide-react";

/** The icons a category picks from, by lucide name (the API keeps the name). Imported one by one: all of lucide would
 * weigh the app down. */
export const categoryIcons: Record<string, LucideIcon> = {
  utensils: Utensils,
  coffee: Coffee,
  "shopping-cart": ShoppingCart,
  bus: Bus,
  car: Car,
  bike: Bike,
  fuel: Fuel,
  plane: Plane,
  house: House,
  wrench: Wrench,
  receipt: Receipt,
  wifi: Wifi,
  smartphone: Smartphone,
  laptop: Laptop,
  "party-popper": PartyPopper,
  music: Music,
  "gamepad-2": Gamepad2,
  "book-open": BookOpen,
  dumbbell: Dumbbell,
  "heart-pulse": HeartPulse,
  "shopping-bag": ShoppingBag,
  shirt: Shirt,
  sparkles: Sparkles,
  "paw-print": PawPrint,
  baby: Baby,
  "graduation-cap": GraduationCap,
  gift: Gift,
  briefcase: Briefcase,
  "hand-coins": HandCoins,
  "trending-up": TrendingUp,
  "piggy-bank": PiggyBank,
  landmark: Landmark,
  "undo-2": Undo2,
  "circle-ellipsis": CircleEllipsis,
};

/** The category icon of name; an unknown name (the API takes any) shows as Other's. */
export const categoryIcon = (name: string): LucideIcon => categoryIcons[name] ?? CircleEllipsis;

/** The icons a payment method picks from, as internal/usecase/methods has them. */
export const methodIcons: Record<string, LucideIcon> = {
  "credit-card": CreditCard,
  banknote: Banknote,
  landmark: Landmark,
  smartphone: Smartphone,
  wallet: Wallet,
  ticket: Ticket,
};

/** The payment method icon of name; a card for a list kept offline from before methods had one. */
export const methodIcon = (name?: string): LucideIcon => methodIcons[name ?? ""] ?? CreditCard;

/** The kipit-labs colours a category takes one of, as internal/usecase/categories has them. */
export const PALETTE = ["#ff4fa3", "#8b5cf6", "#3dd6b0", "#f5c518", "#ff6b4a", "#38bdf8", "#a3e635", "#ff9f1c", "#4f6bff", "#e5e5ea"];
