export interface Plant { id:number; name:string; variety:string; container_size:string; default_grow_days:number; space_units:number; historical_yield?:number; average_grow_days?:number; active_batches:number; has_image:boolean; image_updated_at?:string }
export interface PlantInput { name:string; variety:string; container_size:string; default_grow_days:number; space_units:number }
export type BatchStatus = 'growing'|'ready'|'completed'|'cancelled'
export interface Batch { id:number; plant_id:number; plant_name:string; growing_area_id?:number; growing_area_name?:string; started_quantity:number; current_quantity:number; expected_yield:number; expected_quantity:number; started_at:string; expected_ready_at:string; actual_ready_at?:string; actual_ready_quantity?:number; status:BatchStatus; notes:string }
export interface BatchInput { plant_id:number; growing_area_id?:number|null; started_quantity:number; current_quantity:number; expected_yield:number; started_at:string; expected_ready_at:string; status:'growing'|'ready'; notes:string }
export interface ForecastPeriod { label:string; date:string; quantity:number }
export interface ForecastRow { plant_id:number; plant_name:string; periods:ForecastPeriod[] }
export interface ForecastResponse { generated_at:string; rows:ForecastRow[] }
export interface PlanResult { plant_id:number; target_quantity:number; yield:number; yield_source:'historical'|'user_estimate'; grow_days:number; grow_days_source:'historical'|'plant_default'; required_start_quantity:number; recommended_start_at:string; space_required:number; capacity_suggestions:Array<{site_id:number;site_name:string;area_id:number;area_name:string;available:number;enough:boolean}> }
export interface ApiError { error?: { message?:string; fields?:Record<string,string> } }
export interface User { id:number; name:string; email:string; preferred_locale:AppLocale|null; created_at:string; updated_at:string }
export type AppLocale = 'en'|'uk'|'es'|'he'|'pl'|'de'|'fr'|'pt-BR'|'it'|'nl'
export interface Nursery { id:number; name:string; country?:string|null; timezone:string; created_at:string; updated_at:string }
export interface Subscription { plan:'free'|'grower'|'pro'|'business'; status:'beta'|'active'|'past_due'|'canceled'; trial_ends_at?:string|null; current_period_ends_at?:string|null }
export interface AuthState { user:User; nursery:Nursery|null; subscription:Subscription|null; csrf_token:string }
export type PlanCode = 'free'|'grower'|'pro'|'business'
export interface PlanUsageItem { current:number; limit:number }
export interface AccountPlan { plan:{code:PlanCode;name:string;price_monthly:number;max_sites:number;max_users:number;max_plants:number;max_active_batches:number};usage:{sites:PlanUsageItem;users:PlanUsageItem;plants:PlanUsageItem;active_batches:PlanUsageItem};features:Record<string,boolean>;beta_override:boolean }

export interface Capacity { total:number;used:number;available:number;occupancy_percent:number;active_batches:number }
export interface Site { id:number;name:string;code?:string;country?:string;timezone:string;is_active:boolean;growing_areas:number;active_batches:number;capacity:Capacity }
export interface SiteInput { name:string;code:string;country:string;timezone:string;is_active:boolean }
export interface AreaBatch { id:number;plant_name:string;current_quantity:number;space_usage:number;expected_ready_at:string;expected_quantity:number;status:string;layout_x:number;layout_y:number;layout_width:number;layout_height:number;layout_configured:boolean;layout_polygon:number[][] }
export interface GrowingArea { id:number;site_id:number;name:string;type:string;capacity_units:number;notes:string;is_active:boolean;sort_order:number;layout_polygon:number[][];capacity:Capacity;batches?:AreaBatch[] }
export interface GrowingAreaInput { name:string;type:string;capacity_units:number;notes:string;is_active:boolean;sort_order:number }
export interface SiteOverview {site:Site;at:string;capacity:Capacity;areas:GrowingArea[];unassigned_batches:number}
export interface Commitment {id:number;plant_id:number;plant_name:string;customer_name:string;quantity:number;required_at:string;notes:string;status:'active'|'fulfilled'|'cancelled';available:number;shortage:number;uncovered_quantity:number;gross_expected:number;committed:number;net_available:number;available_to_promise:number;created_at:string}
export interface Member {id:number;name:string;email:string;role:'owner'|'member';created_at:string}
