BEGIN;
INSERT INTO users(id,email,password_hash,role,balance,concurrency) VALUES(1,'fixture@example.invalid','!','user',15000,128);
INSERT INTO groups(id,name,platform,rate_multiplier,allow_messages_dispatch) VALUES(31,'经济线路','openai',0.30,true),(32,'优质线路','openai',0.60,true),(33,'高速线路','openai',0.80,true),(34,'备用线路','openai',0.20,true),(35,'异类','anthropic',0.80,true);
INSERT INTO accounts(id,name,platform,type,credentials,concurrency,priority) SELECT n,'fake-'||n,'openai','apikey','{"api_key":"fixture","model_mapping":{"gpt-4o":"gpt-4o"},"base_url":"http://mock:9000"}'::jsonb,16,1 FROM generate_series(31,33)n;
INSERT INTO account_groups(account_id,group_id,priority) SELECT n,n,1 FROM generate_series(31,33)n;
INSERT INTO api_keys(user_id,key,name,group_id) VALUES(1,'key-local-smart','开发用智能密钥',32),(1,'key-local-regular','普通密钥',32);
COMMIT;
INSERT INTO leyia.settings(name,revision,value) VALUES ('smart_keys',1,jsonb_build_object('enabled',true));
