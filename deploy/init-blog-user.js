const blog = db.getSiblingDB(process.env.MONGO_INITDB_DATABASE)
if (!process.env.BLOG_MONGO_PASSWORD) throw new Error('BLOG_MONGO_PASSWORD is required')
blog.createUser({
    user: 'website_blog',
    pwd: process.env.BLOG_MONGO_PASSWORD,
    roles: [{ role: 'readWrite', db: blog.getName() }]
})
