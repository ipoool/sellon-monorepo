UPDATE subscriptions SET sales_page_limit = 0 WHERE plan = 'free' AND sales_page_limit = 1;
UPDATE plans SET sales_page_limit = 0 WHERE tier = 'free' AND sales_page_limit = 1;
